// SPDX-License-Identifier: GPL-3.0-or-later

package vault

// SplitProps returns a note's properties (its YAML front matter; nil when it has none) and its body, as the vault
// reads them.
func SplitProps(content string) (map[string]any, string) {
	lines, body := splitFrontMatter(content)
	if lines == nil {
		return nil, content
	}
	fm := parseFrontMatter(lines)
	return fm.asMap(), body
}
