import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import yaml

sys.path.insert(0, str(Path(__file__).resolve().parent))
import generate_config_and_run as gen


def cluster_config(*extra_args):
    argv = ["generate_config_and_run.py", "-f", "data/openb_pod_list_small", "-tune", "1.3", "-tuneseed", "42", *extra_args]
    with mock.patch.object(sys, "argv", argv):
        args = gen.get_args()
    with tempfile.TemporaryDirectory() as tmp:
        path = gen.generate_cluster_config(args, Path(tmp))
        with open(path) as f:
            return yaml.safe_load(f)["spec"]["customConfig"]


class TieBreakOptionTest(unittest.TestCase):
    def test_default_writes_no_tie_break_key(self):
        self.assertNotIn("randomTieBreak", cluster_config())

    def test_name_writes_no_tie_break_key(self):
        self.assertNotIn("randomTieBreak", cluster_config("--tie-break", "name"))

    def test_random_writes_the_key_as_true(self):
        self.assertIs(cluster_config("--tie-break", "random").get("randomTieBreak"), True)


if __name__ == "__main__":
    unittest.main()
