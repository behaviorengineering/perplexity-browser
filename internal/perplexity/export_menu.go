package perplexity

import (
	"errors"
	"fmt"
	"time"

	"github.com/mxschmitt/playwright-go"
)

func tryMoreMenuDownload(page playwright.Page, exportDir, threadID string) (string, error) {
	opener, err := openMoreOptionsMenu(page)
	if err != nil {
		return "", err
	}
	// Give the menu a moment to mount.
	time.Sleep(350 * time.Millisecond)

	var attempts []error
	for _, label := range ExportMenuPatterns {
		loc := findExportControl(page, label)
		if loc == nil {
			attempts = append(attempts, fmt.Errorf("%s: not found", label))
			continue
		}
		if err := waitLocatorVisible(loc, 2_500); err != nil {
			attempts = append(attempts, fmt.Errorf("%s: not visible: %w", label, err))
			continue
		}
		path, err := clickExpectSaveDownload(page, loc, exportDir, threadID, "more-menu")
		if err == nil && path != "" {
			return path, nil
		}
		if err != nil {
			attempts = append(attempts, fmt.Errorf("%s: download: %w", label, err))
		} else {
			attempts = append(attempts, fmt.Errorf("%s: download: empty path", label))
		}
	}
	// Close menu so Deep Research controls stay clickable.
	_ = page.Keyboard().Press("Escape")
	return "", MenuDownloadError("no more-menu download completed", opener, attempts)
}

func openMoreOptionsMenu(page playwright.Page) (string, error) {
	force := playwright.LocatorClickOptions{Force: playwright.Bool(true), Timeout: playwright.Float(5_000)}
	var clickErrs []error
	if opener, ok := clickMoreByRoleName(page, force, &clickErrs); ok {
		return opener, nil
	}
	if opener, ok := clickMoreByAria(page, force, &clickErrs); ok {
		return opener, nil
	}
	return clickMoreBesideShare(page, force, clickErrs)
}

func clickFirstLocator(loc playwright.Locator, force playwright.LocatorClickOptions, what string, clickErrs *[]error) bool {
	n, err := loc.Count()
	if err != nil {
		*clickErrs = append(*clickErrs, fmt.Errorf("count %s: %w", what, err))
		return false
	}
	if n == 0 {
		return false
	}
	if err := loc.First().Click(force); err != nil {
		*clickErrs = append(*clickErrs, fmt.Errorf("click %s: %w", what, err))
		return false
	}
	return true
}

func clickMoreByRoleName(page playwright.Page, force playwright.LocatorClickOptions, clickErrs *[]error) (string, bool) {
	for _, re := range MoreOptionsNamePatterns {
		loc := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: re})
		if clickFirstLocator(loc, force, "role="+re.String(), clickErrs) {
			return "role=button name=" + re.String(), true
		}
	}
	return "", false
}

func clickMoreByAria(page playwright.Page, force playwright.LocatorClickOptions, clickErrs *[]error) (string, bool) {
	for _, sel := range MoreOptionsAriaSelectors {
		if clickFirstLocator(page.Locator(sel), force, sel, clickErrs) {
			return sel, true
		}
	}
	return "", false
}

func clickMoreBesideShare(page playwright.Page, force playwright.LocatorClickOptions, clickErrs []error) (string, error) {
	share := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: ShareButtonPattern})
	n, err := share.Count()
	if err != nil {
		return "", newErr("openMoreOptionsMenu", CodeUnavailable, "more options control not found", errors.Join(append(clickErrs, err)...))
	}
	if n == 0 {
		return "", newErr("openMoreOptionsMenu", CodeUnavailable, "more options control not found", errors.Join(clickErrs...))
	}
	// The more-options control is the button immediately left of Share in the thread toolbar.
	for _, xp := range []string{
		`xpath=preceding-sibling::button[1]`,
		`xpath=preceding::button[1]`,
	} {
		if clickFirstLocator(share.First().Locator(xp), force, xp, &clickErrs) {
			return "share-toolbar:" + xp, nil
		}
	}
	return "", newErr("openMoreOptionsMenu", CodeUnavailable, "more options control not found (next to Share)", errors.Join(clickErrs...))
}
