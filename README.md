# Jill

Bot para Discord desenvolvido em Go com o objetivo de corrigir e sanitizar URLs compartilhadas em canais (substituindo links de redes sociais por proxies de visualização/embed otimizados).

## 🚀 Funcionalidades

- **Sanitização de URLs**: Substituição de links de serviços como X (Twitter), TikTok, Instagram, etc., por frontends de visualização ricos no Discord.
- **Cache de Mensagens**: Cache com limite de tempo e exclusão automática de links processados.
- **Execução como Serviço**: Suporte a systemd (`jill.service`) e automação via `Makefile`.

## ⚙️ Configuração

1. Copie o arquivo de exemplo de ambiente:
   ```bash
   cp .env.example .env
   ```
2. Defina seu token de bot do Discord no arquivo `.env`:
   ```env
   DISCORD_TOKEN=seu_token_aqui
   ```
3. Configure os domínios e regras de substituição em `config.json`.

## 🛠️ Compilação e Execução

```bash
# Executar testes
make test

# Compilar binário
make build

# Executar localmente
./jill
```
