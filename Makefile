BINARY_NAME = jill
IMAGE_NAME  = localhost/jill:latest
SERVICE     = jill.service

.PHONY: help test vet build container-build run status logs restart stop clean

help:
	@echo "Alvos disponíveis para $(BINARY_NAME):"
	@echo "  make test             - Executa os testes unitários"
	@echo "  make vet              - Executa o analisador estático do Go"
	@echo "  make build            - Compila o binário otimizado para Linux (x86_64)"
	@echo "  make container-build  - Constrói a imagem Podman ($(IMAGE_NAME))"
	@echo "  make status           - Verifica o status do serviço no systemd --user"
	@echo "  make logs             - Acompanha os logs em tempo real via journalctl"
	@echo "  make restart          - Reinicia o serviço no systemd --user"
	@echo "  make stop             - Para o serviço no systemd --user"
	@echo "  make clean            - Remove binários compilados locais"

test:
	go test -v ./...

vet:
	go vet ./...

build:
	CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o $(BINARY_NAME) .

container-build:
	podman build -t $(IMAGE_NAME) .

status:
	systemctl --user status $(SERVICE) --no-pager

logs:
	journalctl --user -u $(SERVICE) -f

restart:
	systemctl --user restart $(SERVICE)

stop:
	systemctl --user stop $(SERVICE)

clean:
	rm -f $(BINARY_NAME)
