golang开发

1. win: 安装consul
下载（配置在全局变量 \consul）
版本：consul --version
启动：consul agent -dev
作用：监控http、grpc服务

2. win: 安装buf
下载（配置在全局变量 \buf\bin）
版本：buf --version
作用：一键生成grpc服务

3. win: 安装grpcui
下载（go install github.com/fullstorydev/grpcui/cmd/grpcui@latest）
版本：grpcui --version
启动：grpcui -plaintext localhost:9922
作用：查看grpc服务，可模拟请求

4. win: 安装sqlite3
下载（go get github.com/mattn/go-sqlite3）
版本：sqlite3 --version
作用：不连接mysql
依赖：gcc，aarch64-none-linux-gnu-gcc （c++插件）
运行：set CGO_ENABLED=1 (amd64 win64: set CC=gcc    arm64：set CC=aarch64-none-linux-gnu-gcc)
打包：set CGO_ENABLED=1 (amd64 win64: set CC=gcc    arm64：set CC=aarch64-none-linux-gnu-gcc)

5. win: 安装gcc  安装aarch64-none-linux-gnu-gcc（https://developer.arm.com/downloads/-/arm-gnu-toolchain-downloads）
下载（配置在全局变量 \msys2\mingw64\bin） （配置在全局变量 \msys2\mingw64\arm-gnu-toolchain-14.2.rel1-mingw-w64-i686-aarch64-none-linux-gnu\bin）
版本：gcc --version  aarch64-none-linux-gnu-gcc --version
作用：go-sqlite3驱动

