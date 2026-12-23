# Проверка мониторинга под нагрузкой

200 запросов `GET /api/communities/popular?limit=5` к работающему серверу: четыре параллельных клиента, пауза 0,5 с между запросами каждого клиента

```text
$ sort "$LOAD_RESULTS" | uniq -c
    200 200
```

`docker stats --no-stream` до нагрузки:

```text
NAME              CPU %     MEM USAGE / LIMIT     NET I/O
kvmm-auth         0.26%     19.53MiB / 3.819GiB   7.5MB / 31.5MB
kvmm-backend      0.28%     14.61MiB / 3.819GiB   8.98MB / 35MB
kvmm-community    0.27%     14.61MiB / 3.819GiB   6.68MB / 33.5MB
kvmm-onlineconf   0.31%     12.99MiB / 3.819GiB   30.1MB / 40.6MB
kvmm-posts        0.57%     22.11MiB / 3.819GiB   13.9MB / 42.5MB
kvmm-user         0.33%     11.19MiB / 3.819GiB   8.48MB / 45.8MB
kvmm-postgres     5.49%     63.5MiB / 3.819GiB    98.1MB / 546MB
kvmm-frontend     0.00%     69.86MiB / 3.819GiB   1.25MB / 16.1MB
kvmm-nginx        0.00%     8.941MiB / 3.819GiB   38.2MB / 41.1MB
```

Во время нагрузки:

```text
NAME              CPU %     MEM USAGE / LIMIT     NET I/O
kvmm-auth         0.22%     19.53MiB / 3.819GiB   7.5MB / 31.5MB
kvmm-backend      0.20%     14.62MiB / 3.819GiB   8.98MB / 35MB
kvmm-community    0.94%     21.39MiB / 3.819GiB   6.78MB / 33.6MB
kvmm-onlineconf   0.21%     12.99MiB / 3.819GiB   30.1MB / 40.6MB
kvmm-posts        0.21%     22.11MiB / 3.819GiB   13.9MB / 42.5MB
kvmm-user         0.20%     11.19MiB / 3.819GiB   8.48MB / 45.8MB
kvmm-postgres     5.90%     72.31MiB / 3.819GiB   98.1MB / 546MB
kvmm-frontend     0.00%     69.86MiB / 3.819GiB   1.25MB / 16.1MB
kvmm-nginx        5.68%     9.023MiB / 3.819GiB   38.3MB / 41.4MB
```

`CPU %` — доля одного ядра, `MEM USAGE` — занятая память, `NET I/O` — накопленный входящий / исходящий трафик. В снимке во время нагрузки CPU `community` составил 0,94% против 0,27% до нагрузки; это отдельные снимки, а не средние значения. Округление сетевых счётчиков PostgreSQL не позволяет определить изменение трафика по этим снимкам.

Состояние подключений при проверке во время нагрузки:

```text
   usename    | state  | count
--------------+--------+-------
 kvmm         | active |     1
 kvmm_app     | idle   |     5
 kvmm_monitor | idle   |     1
(3 rows)
```
