package perplexity

import (
	"fmt"
	"regexp"

	"github.com/mxschmitt/playwright-go"
)

func setModeViaLegacyPills(page playwright.Page, mode string) error {
	force := playwright.LocatorClickOptions{Force: playwright.Bool(true), Timeout: playwright.Float(8_000)}

	opened := false
	for _, name := range ModeOpenButtonNames {
		btn := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: name, Exact: playwright.Bool(true)})
		n, err := btn.Count()
		if err != nil || n == 0 {
			btn = page.GetByRole("button", playwright.PageGetByRoleOptions{Name: regexp.MustCompile("(?i)^" + regexp.QuoteMeta(name) + "$")})
			n, err = btn.Count()
		}
		if err != nil || n == 0 {
			continue
		}
		if err := btn.First().Click(force); err == nil {
			opened = true
			_ = waitComposeReady(page, 3_000)
			break
		}
	}
	if !opened {
		return fmt.Errorf("legacy mode pills not found")
	}

	if mode == ModeDeep {
		deep := page.GetByRole("menuitem", playwright.PageGetByRoleOptions{Name: DeepResearchMenuPattern})
		n, _ := deep.Count()
		if n == 0 {
			deep = page.GetByText(DeepResearchMenuPattern)
			n, _ = deep.Count()
		}
		if n == 0 {
			return &ErrUIChanged{Op: "mode_select", Msg: "Deep research option not found (legacy menu)"}
		}
		if err := deep.First().Click(force); err != nil {
			return &ErrUIChanged{Op: "mode_click", Msg: err.Error()}
		}
		_ = waitComposeReady(page, 3_000)
		return nil
	}

	searchItem := page.GetByRole("menuitem", playwright.PageGetByRoleOptions{Name: SearchMenuPattern})
	n, _ := searchItem.Count()
	if n > 0 {
		_ = searchItem.First().Click(force)
	}
	_ = waitComposeReady(page, 3_000)
	return nil
}
