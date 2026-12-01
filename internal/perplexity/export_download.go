package perplexity

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mxschmitt/playwright-go"
)

func tryDeepResearchDownload(page playwright.Page, exportDir, threadID string) (string, error) {
	var attempts []error
	for _, label := range DeepResearchDownloadPatterns {
		loc := findExportControl(page, label)
		if loc == nil {
			attempts = append(attempts, fmt.Errorf("%s: not found", label))
			continue
		}
		if err := waitLocatorVisible(loc, 1_500); err != nil {
			attempts = append(attempts, fmt.Errorf("%s: not visible: %w", label, err))
			continue
		}
		path, err := clickExpectSaveDownload(page, loc, exportDir, threadID, "deep-research")
		if err == nil && path != "" {
			return path, nil
		}
		if err != nil {
			attempts = append(attempts, fmt.Errorf("%s: download: %w", label, err))
		} else {
			attempts = append(attempts, fmt.Errorf("%s: download: empty path", label))
		}
	}
	return "", MenuDownloadError("no deep research download control completed", "", attempts)
}

func findExportControl(page playwright.Page, label string) playwright.Locator {
	re := regexp.MustCompile(label)
	roles := []playwright.AriaRole{
		*playwright.AriaRoleMenuitem,
		*playwright.AriaRoleButton,
		*playwright.AriaRoleLink,
	}
	for _, role := range roles {
		opt := page.GetByRole(role, playwright.PageGetByRoleOptions{Name: re})
		if cn, _ := opt.Count(); cn > 0 {
			return opt
		}
	}
	opt := page.GetByText(re)
	if cn, _ := opt.Count(); cn > 0 {
		return opt
	}
	return nil
}

func clickExpectSaveDownload(page playwright.Page, loc playwright.Locator, exportDir, threadID, label string) (string, error) {
	force := playwright.LocatorClickOptions{Force: playwright.Bool(true), Timeout: playwright.Float(5_000)}
	dl, err := page.ExpectDownload(func() error {
		return loc.First().Click(force)
	}, playwright.PageExpectDownloadOptions{
		Timeout: playwright.Float(20_000),
	})
	if err != nil {
		return "", err
	}
	return saveDownloadAsMarkdown(dl, exportDir, threadID, label)
}

func saveDownloadAsMarkdown(dl playwright.Download, exportDir, threadID, label string) (string, error) {
	if dl == nil {
		return "", fmt.Errorf("nil download")
	}
	suggested := dl.SuggestedFilename()
	if LooksLikePDFName(suggested) {
		return "", fmt.Errorf("download was PDF, not markdown (%s)", suggested)
	}
	// Prefer our stable name; keep extension hint from suggested when useful.
	baseLabel := label
	if suggested != "" && !looksLikeGUID(suggested) {
		baseLabel = strings.TrimSuffix(filepath.Base(suggested), filepath.Ext(suggested))
		if baseLabel == "" {
			baseLabel = label
		}
	}
	target := ExportTargetPath(exportDir, threadID, baseLabel)
	if err := dl.SaveAs(target); err != nil {
		return "", fmt.Errorf("save download: %w", err)
	}
	body, err := os.ReadFile(target)
	if err != nil {
		return "", err
	}
	if IsPDFBytes(body) {
		_ = os.Remove(target)
		return "", fmt.Errorf("download was PDF, not markdown (%s)", suggested)
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return target, nil
	}
	return abs, nil
}
