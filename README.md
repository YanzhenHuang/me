```bash
protoc --proto_path=proto --go_out=internal/store/pb --go_opt=paths=source_relative index.proto
```