# IP 地区数据

`ip2region_v4.xdb` 用于后台「访客记录」显示访客的大概地区，只在本机查询。

- 来源：[ip2region](https://github.com/lionsoul2014/ip2region) v3.18.0 的 `data/ip2region_v4.xdb`，Apache-2.0 / MIT 双许可。
- SHA-256：`8e31bbdccb5bf21028af10592d4312ec975da0bffa108c0c5d862a12190f9ad3`
- 只含 IPv4。IPv6 数据另需约 37 MB，没有放入。
- 更新：下载新版本的同名文件替换，运行 `go test ./service/blog -run TestRegionFinder`，并更新本文件的版本和校验值。
