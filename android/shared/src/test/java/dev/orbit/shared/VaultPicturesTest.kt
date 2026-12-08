// SPDX-License-Identifier: GPL-3.0-or-later
package dev.orbit.shared

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** Pictures written inside a note (docs/NOTES.md 1 and 4): where they point, and how the reader parses them. */
class VaultPicturesTest {
    private val note = "Meetings/2026-12-09 — Pricing review.md"

    @Test fun candidatesAreNextToTheNoteFirstThenFromTheRoot() {
        assertEquals(listOf("Meetings/shot.png", "shot.png"), Vault.candidates(note, "shot.png"))
        assertEquals(listOf("Meetings/shot.png", "shot.png"), Vault.candidates(note, "./shot.png"))
        assertEquals(listOf("Meetings/a/b/shot.png", "a/b/shot.png"), Vault.candidates(note, "a/./b/shot.png"))
        // A sub folder of the note's folder, as Orbit writes a meeting's screenshots.
        assertEquals(
            listOf("Meetings/2026-12-09 — Pricing review/shots/0007.jpg", "2026-12-09 — Pricing review/shots/0007.jpg"),
            Vault.candidates(note, "2026-12-09 — Pricing review/shots/0007.jpg"),
        )
        // ../ climbs to the parent folder; past the vault's root it is refused (the root's try too).
        assertEquals(listOf("Files/x.png"), Vault.candidates(note, "../Files/x.png"))
        assertEquals(listOf("Files/x.png"), Vault.candidates("A/B/n.md", "../../Files/x.png"))
        assertTrue(Vault.candidates(note, "../../etc/passwd").isEmpty())
        assertTrue(Vault.candidates("top.md", "../x.png").isEmpty())
        // A note at the top: one place to look. A leading / starts at the root.
        assertEquals(listOf("pics/x.png"), Vault.candidates("top.md", "pics/x.png"))
        assertEquals(listOf("Files/x.png"), Vault.candidates(note, "/Files/x.png"))
        assertTrue(Vault.candidates(note, "  ").isEmpty())
        assertNull(Vault.normalize("a/../../b"))
        assertEquals("b", Vault.normalize("a/../b"))
    }

    @Test fun picturesAreParsedWithTheirEscapes() {
        fun pic(s: String) = Markdown.inline(s).single().link as MdTarget.Picture
        assertEquals(MdTarget.Picture("2026-12-09 — Pricing review/shots/0007.jpg", "Pricing slide"), pic("![Pricing slide](2026-12-09%20—%20Pricing%20review/shots/0007.jpg)"))
        // %28 %29 %23 %3F %25: brackets, # ? and % of a name.
        assertEquals("Shots (old)/#1 why?/100%.png", pic("![a](Shots%20%28old%29/%231%20why%3F/100%25.png)").target)
        // <…>: spaces and a ")" written as they are.
        assertEquals(MdTarget.Picture("my shots/a (1).png", "a"), pic("![a](<my shots/a (1).png>)"))
        assertEquals(MdTarget.Picture("x.png", ""), pic("""![](x.png "a title")"""))
        // Obsidian: by name, a |300 is a size and no caption.
        assertEquals(MdTarget.Picture("shot.png", "", wiki = true), pic("![[shot.png|300]]"))
        assertEquals(MdTarget.Picture("shot.png", "The board", wiki = true), pic("![[shot.png|The board]]"))
        // The label until it loads is the caption, else the file's name.
        assertEquals("🖼 0007.jpg", Markdown.inline("![](s/0007.jpg)").single().text)
    }

    @Test fun webPicturesAndOtherFilesStayLinks() {
        assertEquals(MdTarget.Url("https://example.org/a.png"), Markdown.inline("![web](https://example.org/a.png)").single().link)
        assertNull(Markdown.inline("![x](data:image/png;base64,AAAA)").single().link)
        assertEquals(MdTarget.Note("Plan.md"), Markdown.inline("![x](Plan.md)").single().link)
        assertEquals(MdTarget.Note("map.svg"), Markdown.inline("![[map.svg]]").single().link) // SVG is never shown
    }

    @Test fun aPictureLineBecomesItsOwnBlock() {
        val md = "Before the slide.\n![Pricing slide](shots/0007.jpg)\n![](shots/0008.jpg)\n\n[Transcript](t%20x/transcript.md)\n\nSee ![a](b.png) here."
        val b = Markdown.parse(md)
        assertEquals(
            listOf<MdBlock>(
                MdBlock.Paragraph(listOf(MdSpan("Before the slide."))),
                MdBlock.Image(MdTarget.Picture("shots/0007.jpg", "Pricing slide")),
                MdBlock.Image(MdTarget.Picture("shots/0008.jpg", "")),
                MdBlock.Paragraph(listOf(MdSpan("Transcript", link = MdTarget.Note("t x/transcript.md")))),
                MdBlock.Paragraph(listOf(MdSpan("See"))),
                MdBlock.Image(MdTarget.Picture("b.png", "a")),
                MdBlock.Paragraph(listOf(MdSpan("here."))),
            ),
            b,
        )
        // In a list it stays a link the reader opens.
        val item = Markdown.parse("- ![a](b.png)").single() as MdBlock.Item
        assertEquals(MdTarget.Picture("b.png", "a"), item.spans.single().link)
    }

    @Test fun picturesAndLinksResolveAgainstTheVault() {
        val links = VaultLinks(listOf("Meetings/2026-12-09 — Pricing review/shots/0007.jpg", "Meetings/2026-12-09 — Pricing review/transcript.md", "Files/Logo.PNG", "shot.png"))
        assertEquals("Meetings/2026-12-09 — Pricing review/shots/0007.jpg", links.picture(MdTarget.Picture("2026-12-09 — Pricing review/shots/0007.jpg", ""), note))
        // From the root when it isn't next to the note; the vault's own spelling.
        assertEquals("Files/Logo.PNG", links.picture(MdTarget.Picture("files/logo.png", ""), note))
        assertEquals("shot.png", links.picture(MdTarget.Picture("shot.png", ""), note))
        // Not in the list (yet): the first place to try. Out of the vault: none.
        assertEquals("Meetings/new.png", links.picture(MdTarget.Picture("new.png", ""), note))
        assertNull(links.picture(MdTarget.Picture("../../x.png", ""), note))
        // ![[Logo.PNG]] by name, wherever it is.
        assertEquals("Files/Logo.PNG", links.picture(MdTarget.Picture("logo.png", "", wiki = true), note))
        // A relative link to another note.
        assertEquals("Meetings/2026-12-09 — Pricing review/transcript.md", links.resolve("2026-12-09 — Pricing review/transcript.md", note))
    }
}
