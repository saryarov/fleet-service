// Ровно эти версии стоят на платформе. Другие модули на проверке недоступны:
// платформа собирает сервис без сети и не скачивает зависимости из репозитория.
module fleet

go 1.25.0

require (
	github.com/go-chi/chi/v5 v5.5.0
	github.com/lib/pq v1.12.3
	github.com/stretchr/testify v1.12.1
)

require go.yaml.in/yaml/v3 v3.0.5 // indirect
