import json
import os
import signal
import time
from concurrent import futures

import grpc
from grpc_health.v1 import health, health_pb2, health_pb2_grpc

from opentelemetry import trace, metrics
from opentelemetry.sdk.resources import Resource, SERVICE_NAME
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from opentelemetry.exporter.otlp.proto.grpc.trace_exporter import OTLPSpanExporter
from opentelemetry.sdk.metrics import MeterProvider
from opentelemetry.exporter.prometheus import PrometheusMetricReader
from opentelemetry.instrumentation.grpc import GrpcInstrumentorServer
from prometheus_client import start_http_server

import model_pb2
import model_pb2_grpc


def setup_telemetry(service_name: str, metrics_port: int):
    resource = Resource(attributes={SERVICE_NAME: service_name})

    otlp_endpoint = os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT", "otel-collector:4317")
    trace_exporter = OTLPSpanExporter(endpoint=otlp_endpoint, insecure=True)
    tp = TracerProvider(resource=resource)
    tp.add_span_processor(BatchSpanProcessor(trace_exporter))
    trace.set_tracer_provider(tp)

    reader = PrometheusMetricReader()
    mp = MeterProvider(resource=resource, metric_readers=[reader])
    metrics.set_meter_provider(mp)

    start_http_server(metrics_port)
    GrpcInstrumentorServer().instrument()

    return tp, mp


class DealModelService(model_pb2_grpc.ModelServiceServicer):
    def __init__(self, meter):
        self._run_duration = meter.create_histogram(
            name="model_run_duration_seconds",
            description="Duration of model Run() calls",
            unit="s",
        )
        self._run_success = meter.create_counter(
            name="model_runs_success_total",
            description="Successful model Run() calls",
        )
        self._run_failure = meter.create_counter(
            name="model_runs_failure_total",
            description="Failed model Run() calls",
        )

    def Run(self, request, context):
        start = time.monotonic()
        try:
            data = json.loads(request.input_json)
            funds = data["funds"]
            output = {
                "total_revenue":   sum(f["total_revenue"]   for f in funds),
                "total_expenses":  sum(f["total_expenses"]  for f in funds),
                "total_ebitda":    sum(f["total_ebitda"]    for f in funds),
                "total_headcount": sum(f["total_headcount"] for f in funds),
                "num_funds":       len(funds),
            }
            self._run_success.add(1)
            return model_pb2.RunResponse(output_json=json.dumps(output))
        except Exception as e:
            self._run_failure.add(1)
            context.abort(grpc.StatusCode.INTERNAL, str(e))
        finally:
            self._run_duration.record(time.monotonic() - start)


def serve():
    tp, mp = setup_telemetry(
        service_name=os.getenv("OTEL_SERVICE_NAME", "deal-model-service"),
        metrics_port=int(os.getenv("METRICS_PORT", "2118")),
    )
    meter = metrics.get_meter("deal-model-service")

    server = grpc.server(futures.ThreadPoolExecutor(max_workers=10))
    model_pb2_grpc.add_ModelServiceServicer_to_server(DealModelService(meter), server)

    health_servicer = health.HealthServicer()
    health_pb2_grpc.add_HealthServicer_to_server(health_servicer, server)
    health_servicer.set("", health_pb2.HealthCheckResponse.SERVING)

    server.add_insecure_port("[::]:50053")
    server.start()
    print("deal-model-service listening on :50053", flush=True)

    def shutdown(signum, _frame):
        print(f"deal-model-service: received signal {signum}, draining", flush=True)
        health_servicer.set("", health_pb2.HealthCheckResponse.NOT_SERVING)
        server.stop(grace=30).wait()
        tp.shutdown()
        mp.shutdown()

    signal.signal(signal.SIGTERM, shutdown)
    signal.signal(signal.SIGINT, shutdown)

    server.wait_for_termination()


if __name__ == "__main__":
    serve()
