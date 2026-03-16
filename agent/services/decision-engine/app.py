from fastapi import FastAPI

app = FastAPI(title="Romino Decision Engine", version="0.1.0")


@app.get("/healthz")
async def healthcheck() -> dict:
    """
    Basic readiness probe for Kubernetes and CI.

    The real implementation will expose endpoints for:
    - Receiving event contexts from Kafka consumers or the Go backend
    - Running the decision pipeline (signal detection -> intent -> friction -> policy -> ranking)
    - Returning recommended actions and confidence scores
    """
    return {"status": "ok"}


@app.get("/_meta")
async def meta() -> dict:
    return {
        "service": "romino-decision-engine",
        "version": "0.1.0",
    }

