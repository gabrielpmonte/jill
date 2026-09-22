# --- Configurações do Raspberry Pi / Diet-Pi ---
PI_HOST ?= navi.local
PI_USER ?= lain
PI_DIR  ?= /home/$(PI_USER)/jill
PI_ARCH ?= arm64

BINARY_NAME = jill
SSH_TARGET  = $(PI_USER)@$(PI_HOST)

.PHONY: test lint build-pi deploy-setup deploy logs status clean restart stop

test:
	go test -v ./...

lint:
	golangci-lint run -E gocognit -E revive -E gosec

# Compila para Linux ARM sem símbolos de debug (-s -w)
build-pi:
	@echo "==> Compilando $(BINARY_NAME) para Linux/$(PI_ARCH)..."
	@if [ "$(PI_ARCH)" = "arm" ]; then \
		GOOS=linux GOARCH=arm GOARM=7 go build -ldflags="-s -w" -o $(BINARY_NAME) .; \
	else \
		GOOS=linux GOARCH=$(PI_ARCH) go build -ldflags="-s -w" -o $(BINARY_NAME) .; \
	fi

# Gera temporariamente o .service resolvendo placeholders
.prepare-service:
	@sed -e "s|{{USER}}|$(PI_USER)|g" \
	     -e "s|{{DIR}}|$(PI_DIR)|g" \
	     jill.service > .jill.service.tmp

# Setup inicial do serviço no Diet-Pi (executado uma vez)
deploy-setup: .prepare-service
	@echo "==> Configurando diretório e habilitando jill.service em $(SSH_TARGET)..."
	ssh $(SSH_TARGET) "mkdir -p $(PI_DIR)"
	scp .jill.service.tmp $(SSH_TARGET):/tmp/jill.service
	ssh -t $(SSH_TARGET) "sudo mv /tmp/jill.service /etc/systemd/system/jill.service && sudo systemctl daemon-reload && sudo systemctl enable jill"
	@rm -f .jill.service.tmp
	@echo "==> Serviço instalado e habilitado com sucesso!"

# Deploy contínuo: compila, envia arquivos e reinicia
deploy: test build-pi .prepare-service
	@echo "==> Enviando binário e configurações para $(SSH_TARGET)..."
	ssh $(SSH_TARGET) "mkdir -p $(PI_DIR)"
	# Envia arquivos para a pasta temporária
	scp $(BINARY_NAME) config.json .jill.service.tmp $(SSH_TARGET):/tmp/
	@if [ -f .env ]; then \
		scp .env $(SSH_TARGET):$(PI_DIR)/.env; \
	fi
	# Move o service, o binário E o config.json para os locais definitivos
	ssh -t $(SSH_TARGET) "sudo mv /tmp/.jill.service.tmp /etc/systemd/system/jill.service && \
		sudo systemctl daemon-reload && \
		chmod +x /tmp/$(BINARY_NAME) && \
		mv -f /tmp/$(BINARY_NAME) $(PI_DIR)/$(BINARY_NAME) && \
		mv -f /tmp/config.json $(PI_DIR)/config.json && \
		sudo systemctl restart jill"
	@rm -f .jill.service.tmp
	@echo "==> Deploy finalizado! Executando verificação de status..."
	@$(MAKE) status

# Operações de monitoramento e controle
status:
	ssh $(SSH_TARGET) "sudo systemctl status jill --no-pager"

# Ver logs (usando sudo para evitar erro de permissão do journalctl)
logs:
	ssh -t $(SSH_TARGET) "sudo journalctl -u jill -f -o cat"

restart:
	ssh -t $(SSH_TARGET) "sudo systemctl restart jill"

stop:
	ssh -t $(SSH_TARGET) "sudo systemctl stop jill"

clean:
	rm -f $(BINARY_NAME) .jill.service.tmp