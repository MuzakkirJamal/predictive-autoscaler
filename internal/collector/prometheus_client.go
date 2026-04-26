package collector

import (
    "context"
    "encoding/json"
    "fmt"
    "io"
    "net/http"
    "net/url"
    "time"
)

type PrometheusClient struct {
    baseURL    string
    httpClient *http.Client
}

func NewPrometheusClient(baseURL string) *PrometheusClient {
    return &PrometheusClient{
        baseURL: baseURL,
        httpClient: &http.Client{Timeout: 10 * time.Second},
    }
}

type QueryRangeResult struct {
    Status string `json:"status"`
    Data   struct {
        ResultType string `json:"resultType"`
        Result     []struct {
            Metric map[string]string `json:"metric"`
            Values [][]interface{}   `json:"values"`
        } `json:"result"`
    } `json:"data"`
}

func (c *PrometheusClient) QueryRange(ctx context.Context, query string, start, end time.Time, step time.Duration) (*QueryRangeResult, error) {
    params := url.Values{}
    params.Set("query", query)
    params.Set("start", fmt.Sprintf("%d", start.Unix()))
    params.Set("end", fmt.Sprintf("%d", end.Unix()))
    params.Set("step", step.String())

    reqURL := fmt.Sprintf("%s/api/v1/query_range?%s", c.baseURL, params.Encode())
    req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
    if err != nil {
        return nil, err
    }

    resp, err := c.httpClient.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()

    body, err := io.ReadAll(resp.Body)
    if err != nil {
        return nil, err
    }

    var result QueryRangeResult
    if err := json.Unmarshal(body, &result); err != nil {
        return nil, err
    }
    if result.Status != "success" {
        return nil, fmt.Errorf("prometheus query failed: %s", string(body))
    }
    return &result, nil
}
