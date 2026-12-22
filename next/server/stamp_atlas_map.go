package main

import (
	"bytes"
	"fmt"
	"image"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
)

func atlasMapEnabled(c *RequestContext) bool {
	return !agentIsDemo(c) && os.Getenv("POSTMARK_AMAP_KEY") != ""
}

// 仅在用户主动加载时请求底图，邮戳、网点标记和检索条件均留在客户端。
func atlasBasemap(c *RequestContext) error {
	if !atlasMapEnabled(c) {
		return apiError(503, "当前环境未配置高德静态地图。")
	}
	q := c.R.URL.Query()
	lng, lat, ok := stampCoord(q.Get("lng") + "," + q.Get("lat"))
	zoom, zErr := strconv.Atoi(q.Get("zoom"))
	width, wErr := strconv.Atoi(q.Get("width"))
	height, hErr := strconv.Atoi(q.Get("height"))
	if !ok || math.Abs(lat) > 85.051129 || zErr != nil || wErr != nil || hErr != nil || zoom < 1 || zoom > 17 || width < 32 || width > 1024 || height < 32 || height > 1024 {
		return apiError(422, "请核对底图中心坐标、尺寸和缩放级别。")
	}
	if err := agentLimit(c, "basemap", 12); err != nil {
		return err
	}
	params := url.Values{"location": {fmt.Sprintf("%.6f,%.6f", lng, lat)}, "size": {fmt.Sprintf("%d*%d", width, height)},
		"zoom": {strconv.Itoa(zoom)}, "scale": {"1"}, "key": {os.Getenv("POSTMARK_AMAP_KEY")}}
	failure := apiError(502, "高德底图暂时不可用，请使用坐标分布视图。")
	req, err := http.NewRequestWithContext(c.Context(), "GET", "https://restapi.amap.com/v3/staticmap?"+params.Encode(), nil)
	if err != nil {
		return failure
	}
	client := http.Client{Transport: agentTransport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return failure
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 5<<20))
	if err != nil || res.StatusCode != 200 || len(data) >= 5<<20 {
		return failure
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || config.Width != width || config.Height != height {
		return failure
	}
	c.W.Header().Set("Content-Type", "image/"+format)
	_, err = c.W.Write(data)
	return err
}
