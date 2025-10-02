# Tiltfile for local development

# Apply Docker Compose configuration
docker_compose('./docker-compose.yml')

# Tag infrastructure services
dc_resource('redis', labels=['infra'])
dc_resource('rabbitmq', labels=['infra'])
dc_resource('jaeger', labels=['infra'])

# Tag application services
dc_resource('manager', labels=['service'])
dc_resource('dispatcher', labels=['service'])
