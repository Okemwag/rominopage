## Romino AI Platform (Python)

This directory will host the Python-based AI and intelligence layer for Romino.

High-level responsibilities:

- Consume behavioral events from Kafka and other sources.
- Detect signals (hesitation, repetition, reversal, delay, failures).
- Infer user intent and estimate friction / churn risk.
- Produce decisions and action recommendations for the Go backend to execute.

Planned structure (mirrors the architectural doc):

- `services/`
  - `signal-detector/`
  - `intent-inference/`
  - `friction-scoring/`
  - `decision-engine/`
  - `action-recommendation/`
- `shared/` – event schemas, data connectors, feature store utilities, telemetry.
- `pipelines/` – training, evaluation, and batch processing.
- `models/` – saved model artifacts.
- `inference/` – realtime and batch inference runners.
- `deployments/` – Docker and Kubernetes manifests.

Initially this will start as a single FastAPI service that bundles the minimal
signal detection and decision logic, then evolve into separate processes as
traffic and organizational needs grow.

