# Build stage
FROM golang:1.25-alpine AS builder

# Ensure reliable module resolution
ENV GOPROXY=https://proxy.golang.org,direct

# Install git for go mod download
RUN apk add --no-cache git

WORKDIR /app

# Copy go workspace file
COPY go.work ./

# Copy shared module
COPY shared/ ./shared/

# Copy manager module
COPY services/manager/ ./services/manager/

# Create a minimal go.work for just manager and shared
RUN echo "go 1.25.0" > go.work && \
    echo "" >> go.work && \
    echo "use ./shared" >> go.work && \
    echo "use ./services/manager" >> go.work

# Set working directory to manager
WORKDIR /app/services/manager

# Download dependencies
RUN go mod download

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o main .

# Final stage
FROM alpine:latest

# Install ca-certificates for HTTPS requests
RUN apk --no-cache add ca-certificates

WORKDIR /root/

# Copy the binary from builder stage
COPY --from=builder /app/services/manager/main .

# Expose port
EXPOSE 8082

# Run the binary
CMD ["./main"]