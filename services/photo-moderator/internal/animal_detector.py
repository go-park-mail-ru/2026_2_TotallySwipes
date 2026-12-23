import cv2
import numpy as np


INPUT_SIZE = 416
CLASS_COUNT = 80
ANIMAL_CLASSES = {15: "cat", 16: "dog"}
CHANNEL_MEAN = np.array([103.53, 116.28, 123.675], dtype=np.float32)
CHANNEL_STD = np.array([57.375, 57.12, 58.395], dtype=np.float32)


class AnimalDetector:
    def __init__(self, model_path, threshold):
        self.net = cv2.dnn.readNetFromONNX(model_path)
        self.net.setPreferableBackend(cv2.dnn.DNN_BACKEND_OPENCV)
        self.net.setPreferableTarget(cv2.dnn.DNN_TARGET_CPU)
        self.threshold = threshold

    def detect(self, image):
        pixels = np.asarray(image)
        height, width = pixels.shape[:2]
        scale = INPUT_SIZE / max(height, width)
        resized_width = max(1, round(width * scale))
        resized_height = max(1, round(height * scale))
        resized = cv2.resize(pixels, (resized_width, resized_height), interpolation=cv2.INTER_AREA)
        canvas = np.zeros((INPUT_SIZE, INPUT_SIZE, 3), dtype=np.uint8)
        top = (INPUT_SIZE - resized_height) // 2
        left = (INPUT_SIZE - resized_width) // 2
        canvas[top:top + resized_height, left:left + resized_width] = resized

        normalized = (canvas.astype(np.float32) - CHANNEL_MEAN) / CHANNEL_STD
        self.net.setInput(cv2.dnn.blobFromImage(normalized))
        outputs = self.net.forward(self.net.getUnconnectedOutLayersNames())
        return animal_scores(outputs, self.threshold)


def animal_scores(outputs, threshold):
    # Для запрета по наличию объекта координаты и удаление повторных рамок не нужны.
    class_outputs = [output.reshape(-1, CLASS_COUNT) for output in outputs if output.shape[-1] == CLASS_COUNT]
    if not class_outputs:
        raise ValueError("unexpected NanoDet model outputs")

    scores = np.concatenate(class_outputs)
    if not np.isfinite(scores).all():
        raise ValueError("invalid NanoDet scores")

    best_classes = scores.argmax(axis=1)
    detections = []
    for class_id, name in ANIMAL_CLASSES.items():
        candidates = scores[best_classes == class_id, class_id]
        if candidates.size:
            score = float(candidates.max())
            if score >= threshold:
                detections.append({"class": name, "score": score})

    return detections
