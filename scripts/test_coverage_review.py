import unittest

from coverage_review import APP, review


class CoverageReviewTests(unittest.TestCase):
    def test_counts_changed_blocks_once(self):
        profile = f"""mode: atomic
{APP}/a.go:1.1,2.1 1 0
{APP}/a.go:4.2,9.3 2 0
{APP}/a.go:11.2,13.3 1 5
{APP}/b.go:4.1,5.1 1 0
{APP}/a.go:11.1,11.3 0 0"""
        diff = "@@ -1 +1,0 @@\n@@ -3 +5 @@\n@@ -6 +8,4 @@ func example()"
        self.assertEqual(review(profile, {"a.go": diff, "b.go": ""}.__getitem__),
                         (2, [("a.go", 5)]))

    def test_deletion_and_unsafe_filename(self):
        profile = f"""mode: atomic
{APP}/a.go:1.1,4.1 1 0
{APP}/x,other.go:1.1,4.1 1 0"""
        self.assertEqual(review(profile, {"a.go": "@@ -1,3 +1,0 @@"}.__getitem__),
                         (0, []))
