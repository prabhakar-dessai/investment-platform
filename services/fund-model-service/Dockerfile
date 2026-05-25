# syntax=docker/dockerfile:1.7

FROM python:3.12-slim

RUN groupadd --system app && useradd --system --gid app --create-home app

WORKDIR /app
COPY requirements.txt ./
RUN pip install --no-cache-dir -r requirements.txt

COPY *.py ./

USER app
EXPOSE 50052
CMD ["python", "-u", "service.py"]
