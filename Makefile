api = ledger-events
repository = clodoaldomarques

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down -v

docker-logs:
	docker compose logs -f $(service)

up: docker-up

down: docker-down

run:
	export $$(cat .env | xargs) && go run cmd/main.go

build:
	docker build -t $(repository)/$(api):$(version) -f scripts/docker/api/Dockerfile .
	docker tag $(repository)/$(api):$(version) $(repository)/$(api):latest

push:
	docker push $(repository)/$(api):$(version)
	docker push $(repository)/$(api):latest

publish: build push

version:
	docker images | grep $(api)

restart: down up

logs:
	docker compose logs $(container)

terraform:
	@if [ ! -d "scripts/terraform/.terraform" ]; then \
		terraform -chdir=scripts/terraform/ init;\
	fi
	until nc -z 192.168.67.2 30002; do echo waiting for localstack; sleep 2; done;
	terraform -chdir=scripts/terraform/ plan
	terraform -chdir=scripts/terraform/ apply -auto-approve

# Aplica somente os manifests. Os recursos AWS do lab são provisionados pelo
# infra-local (`make provision`); o Terraform abaixo é referência para AWS real.
apply:
	kubectl apply -f scripts/k8s/

destroy:
	kubectl delete -f scripts/k8s/ --ignore-not-found

reload: destroy apply


# =============================================================================
# Arquitetura
# =============================================================================

arch-check:
	@./scripts/check-architecture.sh

# =============================================================================
# Diagramas
# =============================================================================

# renderiza docs/model/*.mmd em docs/model/build/*.svg
# usa mermaid-cli local (mmdc) ou, na falta dele, a imagem minlag/mermaid-cli
diagrams:
	@mkdir -p docs/model/build
	@if command -v mmdc >/dev/null 2>&1; then \
		for f in docs/model/*.mmd; do \
			echo "$$f -> docs/model/build/$$(basename "$$f" .mmd).svg"; \
			mmdc -i "$$f" -o "docs/model/build/$$(basename "$$f" .mmd).svg" -b transparent || exit 1; \
		done; \
	elif command -v docker >/dev/null 2>&1; then \
		for f in docs/model/*.mmd; do \
			echo "$$f -> docs/model/build/$$(basename "$$f" .mmd).svg"; \
			docker run --rm -u "$$(id -u):$$(id -g)" -e HOME=/tmp \
				-v "$(CURDIR)/docs/model:/data" minlag/mermaid-cli \
				-i "/data/$$(basename "$$f")" -o "/data/build/$$(basename "$$f" .mmd).svg" -b transparent || exit 1; \
		done; \
	else \
		echo "mermaid-cli não encontrado. Instale com 'npm install -g @mermaid-js/mermaid-cli' ou forneça Docker."; \
		exit 1; \
	fi

diagrams-clean:
	rm -rf docs/model/build

# =============================================================================
# Testes
# =============================================================================

test:
	go test ./... -coverprofile cover.out
	go tool cover -html=cover.out

# =============================================================================
# Benchmark
# =============================================================================

# roda todos os benchmarks, uma vez, com alocação
bench:
	go test -bench=. -benchmem -run=^$$ ./...

# roda com múltiplas amostras (bom para comparar com benchstat)
bench-count:
	go test -bench=. -benchmem -run=^$$ -count=10 ./...

# roda só um benchmark específico (uso: make bench-one name=BenchmarkCreateEvent_Success)
bench-one:
	go test -bench=$(name) -benchmem -run=^$$ ./...

# salva baseline para comparação futura
bench-baseline:
	go test -bench=. -benchmem -run=^$$ -count=10 ./... | tee baseline.txt

# roda de novo depois de otimizar e compara com benchstat
bench-compare:
	go test -bench=. -benchmem -run=^$$ -count=10 ./... | tee after.txt
	benchstat baseline.txt after.txt

# detecta contenção sob concorrência
bench-parallel:
	go test -bench=Parallel -benchmem -run=^$$ -cpu=1,2,4,8 ./...

# =============================================================================
# Profiling
# =============================================================================

# CPU profile do caminho feliz
profile-cpu:
	go test -bench=BenchmarkCreateEvent_Success$$ -run=^$$ -cpuprofile=cpu.prof -benchtime=5s ./internal/core/ledger/application
	go tool pprof -http=:8080 cpu.prof

# memória: total alocado (acha pontos de alocação)
profile-mem:
	go test -bench=BenchmarkCreateEvent_Success$$ -run=^$$ -memprofile=mem.prof -benchtime=5s ./internal/core/ledger/application
	go tool pprof -http=:8080 mem.prof

# memória em uso (acha vazamento)
profile-mem-inuse:
	go tool pprof -inuse_space mem.prof

# goroutine profile (útil se estiver rodando como serviço)
profile-goroutine:
	go tool pprof http://localhost:6060/debug/pprof/goroutine

# trace de execução (investiga escalonamento, bloqueios)
profile-trace:
	go test -bench=BenchmarkCreateEvent_Parallel$$ -run=^$$ -trace=trace.out -benchtime=5s ./internal/core/ledger/application
	go tool trace trace.out

# limpa artefatos de profiling
profile-clean:
	rm -f cpu.prof mem.prof trace.out baseline.txt after.txt