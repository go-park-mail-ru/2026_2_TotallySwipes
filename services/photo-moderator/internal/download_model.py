from pathlib import Path
import sys
import urllib.request


REVISION = "48b10fa505aeb51fbd127fc60a5c660040e823b7"
MODEL_URL = f"https://media.githubusercontent.com/media/opencv/opencv_zoo/{REVISION}/models/object_detection_nanodet/object_detection_nanodet_2022nov.onnx"
LICENSE_URL = f"https://raw.githubusercontent.com/opencv/opencv_zoo/{REVISION}/models/object_detection_nanodet/LICENSE"


def download(target):
    target.mkdir(parents=True, exist_ok=True)
    for url, name in [(MODEL_URL, "nanodet.onnx"), (LICENSE_URL, "NanoDet-LICENSE")]:
        with urllib.request.urlopen(url, timeout=120) as response:
            data = response.read()
        if name.endswith(".onnx") and len(data) < 1024 * 1024:
            raise ValueError("unexpected NanoDet model size")
        (target / name).write_bytes(data)
        print(f"Downloaded {name}: {len(data)} bytes")


if __name__ == "__main__":
    download(Path(sys.argv[1]) if len(sys.argv) > 1 else Path(__file__).resolve().parents[1] / "models")
