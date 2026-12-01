package perplexity

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/mxschmitt/playwright-go"
)

func setModeViaSlashCommand(page playwright.Page, mode string) error {
	box, err := composeBox(page)
	if err != nil {
		return err
	}
	force := playwright.LocatorClickOptions{Force: playwright.Bool(true), Timeout: playwright.Float(8_000)}
	if err := box.Click(force); err != nil {
		return fmt.Errorf("focus compose for /: %w", err)
	}
	// Clear any residual text so "/" opens the command menu, not a filter inside a draft.
	_ = box.Fill("")
	_ = page.Keyboard().Press("Control+A")
	_ = page.Keyboard().Press("Backspace")

	if err := box.PressSequentially("/", playwright.LocatorPressSequentiallyOptions{
		Delay: playwright.Float(20),
	}); err != nil {
		// Keyboard fallback when contenteditable rejects PressSequentially.
		if err2 := page.Keyboard().Type("/"); err2 != nil {
			return fmt.Errorf("type / for modalities: %w", errors.Join(err, err2))
		}
	}
	_ = waitComposeReady(page, 2_000)

	if mode == ModeDeep {
		if err := pickDeepResearchFromSlashMenu(page); err != nil {
			// Dismiss slash menu so later fallbacks / submit are not blocked.
			_ = page.Keyboard().Press("Escape")
			return err
		}
		_ = waitComposeReady(page, 3_000)
		return nil
	}

	// Search inside slash menu when present; otherwise leave default.
	if err := pickSearchFromSlashMenu(page); err != nil {
		_ = page.Keyboard().Press("Escape")
		// Not fatal: home compose defaults to Search.
		return nil
	}
	_ = waitComposeReady(page, 3_000)
	return nil
}

func pickDeepResearchFromSlashMenu(page playwright.Page) error {
	force := playwright.LocatorClickOptions{Force: playwright.Bool(true), Timeout: playwright.Float(8_000)}

	// Filter menu by typing a short label (matches "Deep Research" in the palette).
	_ = page.Keyboard().Type("deep")
	_ = waitComposeReady(page, 1_500)

	item := firstVisibleModalityItem(page, DeepResearchMenuPattern)
	if item == nil {
		return &ErrUIChanged{Op: "mode_select", Msg: "Deep Research not found in / modality menu"}
	}
	if err := item.Click(force); err != nil {
		return &ErrUIChanged{Op: "mode_click", Msg: err.Error()}
	}
	_ = waitComposeReady(page, 1_000)

	// Detail pane "Use" button (screenshot UI) activates the modality.
	if useBtn := firstVisibleUseButton(page); useBtn != nil {
		_ = useBtn.Click(force)
		_ = waitComposeReady(page, 2_000)
	} else {
		// Some builds arm the modality on list selection alone; Enter as backup.
		_ = page.Keyboard().Press("Enter")
		_ = waitComposeReady(page, 1_500)
	}

	// Clear residual "/deep" text if the palette left filter chars in compose.
	if box, err := composeBox(page); err == nil {
		txt, _ := box.InnerText()
		txt = strings.TrimSpace(txt)
		if txt == "" || strings.HasPrefix(txt, "/") || DeepResearchMenuPattern.MatchString(txt) {
			_ = box.Fill("")
		}
	}
	return nil
}

func pickSearchFromSlashMenu(page playwright.Page) error {
	force := playwright.LocatorClickOptions{Force: playwright.Bool(true), Timeout: playwright.Float(5_000)}
	item := firstVisibleModalityItem(page, SearchMenuPattern)
	if item == nil {
		return fmt.Errorf("search modality not in / menu")
	}
	if err := item.Click(force); err != nil {
		return err
	}
	if useBtn := firstVisibleUseButton(page); useBtn != nil {
		_ = useBtn.Click(force)
	}
	return nil
}

func firstVisibleModalityItem(page playwright.Page, name *regexp.Regexp) playwright.Locator {
	// Slash palette may expose options, menuitems, buttons, or plain rows.
	// playwright-go wants AriaRole; untyped string constants convert — variables need cast.
	for _, role := range []playwright.AriaRole{"option", "menuitem", "button", "listitem"} {
		loc := page.GetByRole(role, playwright.PageGetByRoleOptions{Name: name})
		if cand := firstVisibleLocator(loc, 12); cand != nil {
			return cand
		}
	}
	// Text fallback (left-rail row label "Deep Research").
	return firstVisibleLocator(page.GetByText(name), 12)
}

func firstVisibleUseButton(page playwright.Page) playwright.Locator {
	loc := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: ModalityUseButtonPattern})
	return firstVisibleLocator(loc, 8)
}

func firstVisibleLocator(loc playwright.Locator, limit int) playwright.Locator {
	if loc == nil {
		return nil
	}
	n, err := loc.Count()
	if err != nil || n == 0 {
		return nil
	}
	if limit <= 0 || n < limit {
		limit = n
	}
	for i := 0; i < limit && i < n; i++ {
		cand := loc.Nth(i)
		vis, _ := cand.IsVisible()
		if vis {
			return cand
		}
	}
	return nil
}

func deepResearchAlreadyActive(page playwright.Page) bool {
	for _, pat := range DeepResearchActivePatterns {
		re := regexp.MustCompile(pat)
		btn := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: re})
		if firstVisibleLocator(btn, 6) != nil {
			return true
		}
	}
	return false
}

// setModeViaLegacyPills opens the old Search / Deep research control near compose.
