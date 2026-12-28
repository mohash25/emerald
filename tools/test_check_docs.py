"""Focused tests for the documentation checker."""

import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import check_docs


class CheckDocsTests(unittest.TestCase):
    """Exercise success and common documentation errors in isolated repos."""

    def repo(self, files: dict[str, str]) -> Path:
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        for name, content in files.items():
            path = root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(content, encoding="utf-8")
        subprocess.run(["git", "init", "-q"], cwd=root, check=True)
        return root

    def test_success_checks_relative_files_fragments_and_orphans(self) -> None:
        root = self.repo({
            "docs/PLAN.md": "[gate](gates/g.md)\n[child](gates/nested/c.md)\n",
            "docs/COMPATIBILITY.md": "[page](compatibility/c.md)\n",
            "docs/AGENT_WORKFLOW.md": "[page](workflow/w.md)\n",
            "docs/gates/g.md": "# Gate One\n[child](nested/c.md#child-heading)\n",
            "docs/gates/nested/c.md": "# Child Heading\n",
            "docs/compatibility/c.md": "# Compatibility\n",
            "docs/workflow/w.md": "# Workflow\n",
        })
        self.assertEqual(check_docs.check(root), [])

    def test_reports_broken_file_fragment_and_orphan(self) -> None:
        root = self.repo({
            "docs/PLAN.md": "[missing](gates/g.md#absent)\n",
            "docs/COMPATIBILITY.md": "",
            "docs/AGENT_WORKFLOW.md": "",
            "docs/gates/g.md": "# Present\n",
            "docs/compatibility/c.md": "# C\n",
            "docs/workflow/w.md": "# W\n",
        })
        errors = check_docs.check(root)
        self.assertTrue(any("missing heading #absent" in error for error in errors), errors)
        self.assertTrue(any("missing incoming link to docs/compatibility/c.md" in error for error in errors), errors)
        root.joinpath("docs/PLAN.md").write_text("[missing](gates/nope.md)\n", encoding="utf-8")
        errors = check_docs.check(root)
        self.assertTrue(any("missing file gates/nope.md" in error for error in errors), errors)

    def test_heading_slug_preserves_separate_spaces_and_inline_code(self) -> None:
        root = self.repo({
            "docs/PLAN.md": "[anchor](gates/g.md#evaluation-plan--draft-no-engine-selected)\n[accent](gates/g.md#a-b-caf%C3%A9)\n",
            "docs/COMPATIBILITY.md": "", "docs/AGENT_WORKFLOW.md": "",
            "docs/gates/g.md": "### Evaluation plan — draft, no engine selected\n## `A B` Café\n",
        })
        errors = check_docs.check(root)
        self.assertFalse(any("evaluation-plan--draft-no-engine-selected" in error for error in errors), errors)
        self.assertEqual(check_docs.slug("`A B` Café"), "a-b-café")

    def test_multiline_label_and_percent_encoded_fragment(self) -> None:
        root = self.repo({
            "docs/PLAN.md": "[the\nlabel](gates/g.md#caf%C3%A9%2Dheading)\n",
            "docs/COMPATIBILITY.md": "", "docs/AGENT_WORKFLOW.md": "",
            "docs/gates/g.md": "# Café Heading\n",
        })
        self.assertEqual(check_docs.check(root), [])

    def test_ignores_code_links_and_reports_deleted_target_and_nonindex_orphan(self) -> None:
        root = self.repo({
            "docs/PLAN.md": "```md\n[code](gates/missing.md)\n```\n`[inline](gates/also-missing.md)`\n[deleted](gates/deleted.md)\n",
            "docs/COMPATIBILITY.md": "", "docs/AGENT_WORKFLOW.md": "",
            "docs/gates/deleted.md": "# Gone\n", "docs/gates/orphan.md": "# Only non-index reference\n",
            "docs/notes.md": "[orphan](gates/orphan.md)\n",
        })
        (root / "docs/gates/deleted.md").unlink()
        errors = check_docs.check(root)
        self.assertTrue(any("missing file gates/deleted.md" in error for error in errors), errors)
        self.assertFalse(any("missing file gates/missing.md" in error or "also-missing.md" in error for error in errors), errors)
        self.assertTrue(any("missing incoming link to docs/gates/orphan.md" in error for error in errors), errors)


if __name__ == "__main__":
    unittest.main()
