# На сервере

## Серверный режим

Она умеет работать и как admission webhook, и тогда её слышат все, кто меняет что-нибудь в неймспейсе, какой бы программой они ни пользовались: kubectl, k9s, Lens или Argo CD. Жалуется она на неисправные поды этого неймспейса и делает это через предупреждения admission, то есть строки `Warning:`, которые эти программы и так показывают:

```text
$ kubectl -n shop set image deploy/web web=nginx:1.27
Warning: I just wanted to share: pod/web-6d4f8c9b7-xk2lp, it's CrashLoopBackOff. 🥺
Warning: (she just wants to be heard: kubectl annotate namespace shop misogynetes.dev/heard-at=<now>. Misogynetes, a satire of misogynists.)
deployment.apps/web image updated
```

Неймспейс подключают меткой, а отказывать она может только там, где меткой включён режим `enforce`. В таком неймспейсе изменения отклоняются, пока её кто-нибудь не выслушает, то есть не поставит на неймспейс аннотацию `misogynetes.dev/heard-at`. Объект с аннотацией `misogynetes.dev/break-glass=<reason>` она пропускает в любом случае.

```bash
helm install misogynetes oci://ghcr.io/tym83/charts/misogynetes \
  --namespace misogynetes --create-namespace
kubectl label namespace shop misogynetes.dev/mode=warn       # shares only
kubectl label namespace lab  misogynetes.dev/mode=enforce    # also refuses fixes
```

Пока на неймспейсе нет метки, ничего не происходит, а режима для всего кластера нет. Узлы, контроллеры, сервисные аккаунты (если их не включить отдельно), системные неймспейсы, объекты Lease, события и секреты она всегда пропускает без комментариев. У вебхука задано `failurePolicy: Ignore`; если прочитать кластер не получается, он разрешает всё, а прав у него хватает только на чтение подов и неймспейсов. Об одном и том же неймспейсе один и тот же человек получает предупреждения не чаще раза в 5 минут. Подробности — в [главе о чарте](charts/misogynetes/README.md).
