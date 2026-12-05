#!/bin/bash
# Provisiona o tópico SNS usado pelo ledger-events no LocalStack local.
# Idempotente: pode rodar novamente quando o container for reiniciado.
set -euo pipefail

awslocal sns create-topic --name events-sns-topic >/dev/null

echo "localstack-init: ledger-events pronto"
