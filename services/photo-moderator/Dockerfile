FROM python:3.11-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    OMP_NUM_THREADS=1 \
    OPENBLAS_NUM_THREADS=1

WORKDIR /app

COPY services/photo-moderator/requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt \
    && useradd --uid 10001 --create-home moderator

COPY services/photo-moderator/internal/download_model.py ./internal/download_model.py
RUN python internal/download_model.py

COPY services/photo-moderator/internal ./internal
COPY services/photo-moderator/cmd ./cmd

USER moderator
EXPOSE 8080

CMD ["python", "-m", "uvicorn", "app:app", "--app-dir", "cmd", "--host", "0.0.0.0", "--port", "8080", "--workers", "1", "--no-access-log"]
