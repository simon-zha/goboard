import axios from "axios";

const client = axios.create({
  baseURL: "/api",
  timeout: 15000
});

client.interceptors.response.use(
  (response) => response,
  (error) => {
    if (error.response?.data?.error) {
      return Promise.reject(new Error(error.response.data.error));
    }
    return Promise.reject(error);
  }
);

export default client;

