# 麓伴 · 后端基础设施

## 技术架构

- 使用go语言，模块化单体架构，不需要使用微服务架构。
- 不使用MVC模式，使用DDD领域驱动模式，分好domain, application, infrastructure, interface层
- http层使用gin，log框架使用slog，orm框架使用gorm，数据库使用postgres，配置使用YAML（含敏感配置）并配合上validator验证配置是否合法
- 数据库使用 postgres，用户权限采用RBAC控制
- 不需要依赖注入，在main手动装配即可
- 可以采用事件驱动设计
- 使用redis进行热点数据缓存

## 可观测性

- 可观测性方面引入OTel，配合原生slog使用
- 在适当的地方插桩，收集足够的信息

## 构建分发

- 编写Dockerfile文件，将项目打包为一个docker镜像文件（数据库不需要使用docker运行，直接运行在本机）

## 用户认证及权限

- 不使用session记录用户登录状态，使用jwt
- jwt库使用golang-jwt
- jwt设计为access_token, refresh_token，使用redis做好黑名单机制，便于强制用户下线，单设备登录等
- 接口做好用户身份校验

## 网关限流

- 使用redis滑动窗口，做好流量限制。

## s3存储

- 主要使用本地docker部署minio，保存用户上传的图片等， 但也充分保留好后续切换到云服务厂商提供的s3存储

## 数据库

- 设计好RBAC表，在需要时，使用雪花id作为主键
- 雪花id库使用bwmarrin/snowflake

