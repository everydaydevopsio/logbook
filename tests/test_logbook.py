import copy
import json
from pathlib import Path
import unittest

from logbook import analyze, timestamp

START = timestamp('2027-01-04T00:00:00Z')
END = timestamp('2027-01-11T00:00:00Z')


class ReviewTest(unittest.TestCase):
    def setUp(self):
        self.source = json.loads((Path(__file__).resolve().parents[1] / 'examples/synthetic.json').read_text())

    def check(self):
        return analyze([self.source], START, END)['sources'][0]

    def test_idempotent_and_outcomes(self):
        self.assertEqual(self.check(), self.check())
        self.assertEqual(self.check()['observed_events'], 3)
        self.assertEqual(self.check()['acceptance_receipts'], {'acceptance_passed': 1})

    def test_duplicate_and_boundary(self):
        self.source['events'].append(copy.deepcopy(self.source['events'][0]))
        self.source['events'].append(dict(self.source['events'][0], id='e4', at='2027-01-11T00:00:00Z'))
        report = self.check()
        self.assertEqual((report['observed_events'], report['duplicate_events'], report['outside_window']), (3, 1, 1))

    def test_conflict(self):
        self.source['events'].append(dict(self.source['events'][0], tokens=21))
        with self.assertRaises(ValueError):
            self.check()

    def test_unknown_tokens(self):
        self.source['events'][0]['tokens'] = None
        self.assertIsNone(self.check()['observed_turn_tokens'])

    def test_zero_tokens(self):
        self.source['events'][0]['tokens'] = 0
        self.assertEqual(self.check()['observed_turn_tokens'], 0)

    def test_unavailable(self):
        self.source.update(coverage='unavailable', expected_events=None, events=[])
        self.assertIsNone(self.check()['observed_events'])

    def test_unsafe_field(self):
        self.source['events'][0]['prompt'] = 'synthetic canary'
        with self.assertRaises(ValueError):
            self.check()

    def test_missing_denominator(self):
        self.source['expected_events'] = None
        with self.assertRaises(ValueError):
            self.check()
        self.source['coverage'] = 'partial'
        self.assertIsNone(self.check()['expected_events'])


if __name__ == '__main__':
    unittest.main()
