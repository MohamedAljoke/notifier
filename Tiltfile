# Tiltfile for local development

# Apply Docker Compose configuration
docker_compose('./docker-compose.yml')

# Tag services with labels
dc_resource('rabbitmq', labels=['infra'])
dc_resource('manager', labels=['service'])
