# Чего она хочет

## «Мне ничего не нужно»

```text
$ misogynectl gift
I don't need anything. 🙂
$ misogynectl gift
No, really. Nothing. 🙂
$ misogynectl gift
Fine. You asked three times, so maybe you do want to know. What I've been living without:
  • persistentvolumeclaim/data in shop: 91% full
      → kubectl --context prod get --raw /api/v1/nodes/node-1/proxy/stats/summary
  • deployment/web in shop: no memory limit, no readiness probe, image nginx:latest, one replica and no PodDisruptionBudget
      → kubectl --context prod -n shop describe deployment web
  • pod/debug in shop: no owner, so nobody brings it back
      → kubectl --context prod -n shop describe pod debug
None of it was a secret. You could have looked. 🎁
```

Третий ответ — настоящая проверка неймспейса, и к каждой строке приложена команда, которой можно посмотреть самому, ничего не меняя. Она проверяет:

- Deployment, StatefulSet и DaemonSet: контейнеры, для которых в шаблоне не заданы лимит памяти или проверка readiness, образы с тегом `latest` или без тега, единственную реплику, которую не защищает PodDisruptionBudget;
- поды без владельца, которые никто не восстановит;
- заявки на тома в состоянии `Pending` или `Lost` и тома, заполненные хотя бы на 80 % (по данным kubelet, а их дают не все типы томов);
- версии API, к которым на этом API-сервере ещё кто-то обращается, хотя в одном из следующих релизов Kubernetes их удалят (по метрикам самого API-сервера);
- сертификат, который предъявляет API-сервер, за 30 дней до окончания срока, и объекты `Certificate` из cert-manager, которые не готовы, просрочены или вовремя не продлены. Секреты, где лежат сами сертификаты, она не читает.

Флаги `-n <namespace>` и `--context` работают как в kubectl, а с `-A` она просматривает все неймспейсы, кроме `kube-system`, `kube-public` и `kube-node-lease`. Всё, что ей не разрешено читать или что недоступно, она перечисляет в конце («could not check: ...»). Если прочитать не удалось ничего, списка не будет, а код завершения равен 1. До третьего вопроса она ничего не читает, а между вопросами может пройти не больше часа. С 20 декабря по 7 января она заводит этот разговор сама, не чаще раза в день, пока вы не спросите.

## «Я почти готова, пять минут»

```text
$ misogynectl rollout restart deployment/web
deployment.apps/web restarted
I'm almost ready. Five minutes. 💄 (deployment/web: 3 of 3 replicas ready, 0 of 3 on the new version, just restarted)

$ misogynectl rollout status deployment/web
Waiting for deployment "web" rollout to finish: 1 out of 3 new replicas have been updated...
I'm almost ready. Five minutes. 💄 (deployment/web: 3 of 3 replicas ready, 1 of 3 on the new version, 8s since the restart)
Waiting for deployment "web" rollout to finish: 1 old replicas are pending termination...
deployment "web" successfully rolled out
Ready. And you're still in your slippers. 💃 (deployment/web: 3 of 3 replicas ready, 3 of 3 on the new version, 31s since the restart)
```

Пять минут — это его шутка, а числа рядом взяты из состояния самого объекта. Строки kubectl доходят до терминала без изменений через stdout, а её реплики идут в stderr. Пока работает `rollout status`, она смотрит на объект каждые 3 секунды и говорит, когда что-то изменилось, или раз в 30 секунд. О том, что готова, она сообщает только тогда, когда обновление завершилось. Если вы указали в командной строке другого пользователя, токен или сервер (`--as`, `--token`, `--server` и подобные) либо выбрали объект файлом или селектором, она называет только время, без чисел.
