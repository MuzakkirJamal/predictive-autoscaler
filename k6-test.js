import http from 'k6/http';

export const options = {
  scenarios: {
    controlled_load: {
      executor: 'constant-arrival-rate',
      rate: 100,
      timeUnit: '1s',
      duration: '5m',
      preAllocatedVUs: 100,
      maxVUs: 500,
    },
  },
};

export default function () {
  http.get('http://demo-app-service.default.svc.cluster.local:8080/');
}
