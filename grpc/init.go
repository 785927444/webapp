package grpc

import (
	"context"
	"fmt"
	"webapp/config"
	"webapp/logger"

	pb "webapp/grpc/gen/go"
)

type HelloServer struct {
	pb.UnimplementedMyServiceServer
}

// 实现 SayHello 方法
func (s *HelloServer) SayHello(ctx context.Context, req *pb.HelloRequest) (*pb.HelloResponse, error) {
	return &pb.HelloResponse{Message: "Hello, " + req.Name}, nil
}

func Init() {
	// GRPC服务端注册
	if config.Conf.Grpc.Service {
		// 1. 创建gRPC服务实例
		grpcService, err := NewGRPCService()
		if err != nil {
			logger.LogError(fmt.Errorf("创建gRPC服务失败: %v", err))
			return
		}

		// 2. 注册业务服务
		helloServer := &HelloServer{}
		grpcService.RegisterService(&pb.MyService_ServiceDesc, helloServer)

		// 3. 启动服务
		if err := grpcService.Start(); err != nil {
			logger.LogError(fmt.Errorf("启动gRPC服务失败: %v", err))
			return
		}

		// 4. 服务将自动处理优雅关闭
	}
	// GRPC客户端发现
	if config.Conf.Grpc.Client {
		InitGrpcClient()
	}
}
