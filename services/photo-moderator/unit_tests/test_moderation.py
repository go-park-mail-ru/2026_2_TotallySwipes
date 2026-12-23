import io
import threading
import unittest
from unittest.mock import Mock

import numpy as np
from PIL import Image

from internal import moderation as moderator
from internal.animal_detector import animal_scores


class ModerationTests(unittest.TestCase):
    def setUp(self):
        buffer = io.BytesIO()
        Image.new("RGB", (16, 16), "white").save(buffer, format="PNG")
        self.data = buffer.getvalue()
        self.animals = Mock()
        self.animals.detect.return_value = []
        self.nudity = Mock()
        self.nudity.detect.return_value = []
        state = moderator.app.state
        state.animals = self.animals
        state.detector = self.nudity
        state.slot = threading.BoundedSemaphore(1)
        state.threshold = 0.6
        state.animal_threshold = 0.6
        state.hash_distance = 6
        state.reference_hash = None

    def test_cat_and_dog_skip_nudity(self):
        for animal in ("cat", "dog"):
            with self.subTest(animal=animal):
                self.animals.detect.return_value = [{"class": animal, "score": 0.9}]
                result = moderator.analyze(self.data)
                self.assertFalse(result["allowed"])
                self.assertTrue(result["animal_detected"])
                self.assertFalse(result["nudity_checked"])
                self.nudity.detect.assert_not_called()

    def test_without_animals_checks_nudity_next(self):
        order = Mock()
        order.attach_mock(self.animals, "animals")
        order.attach_mock(self.nudity, "nudity")
        result = moderator.analyze(self.data)
        self.assertTrue(result["allowed"])
        self.assertTrue(result["nudity_checked"])
        self.assertEqual([call[0] for call in order.mock_calls], ["animals.detect", "nudity.detect"])

    def test_nudity_blocks_photo(self):
        self.nudity.detect.return_value = [{"class": "FEMALE_BREAST_EXPOSED", "score": 0.9}]
        result = moderator.analyze(self.data)
        self.assertFalse(result["allowed"])
        self.assertTrue(result["nudity_detected"])
        self.assertFalse(result["animal_detected"])

    def test_inference_failure_does_not_allow_photo_and_releases_slot(self):
        self.animals.detect.side_effect = RuntimeError("inference failed")
        with self.assertRaises(RuntimeError):
            moderator.analyze(self.data)
        self.nudity.detect.assert_not_called()
        self.assertTrue(moderator.app.state.slot.acquire(blocking=False))
        moderator.app.state.slot.release()

    def test_matching_reference_still_blocks(self):
        with Image.open(io.BytesIO(self.data)) as image:
            moderator.app.state.reference_hash = moderator.imagehash.phash(image)
        result = moderator.analyze(self.data)
        self.assertFalse(result["allowed"])
        self.assertTrue(result["blocked_image_match"])


class AnimalScoresTests(unittest.TestCase):
    def test_cat_and_dog_classes(self):
        scores = np.zeros((1, 2, 80), dtype=np.float32)
        scores[0, 0, 15] = 0.9
        scores[0, 1, 16] = 0.8
        detections = animal_scores([scores, np.zeros((1, 2, 32))], 0.6)
        self.assertEqual([item["class"] for item in detections], ["cat", "dog"])

    def test_low_score_or_different_best_class_is_not_blocked(self):
        scores = np.zeros((1, 2, 80), dtype=np.float32)
        scores[0, 0, 15] = 0.4
        scores[0, 1, 16] = 0.7
        scores[0, 1, 0] = 0.9
        self.assertEqual(animal_scores([scores], 0.6), [])

    def test_unexpected_outputs_raise(self):
        with self.assertRaises(ValueError):
            animal_scores([np.zeros((1, 2, 32))], 0.6)


if __name__ == "__main__":
    unittest.main()
