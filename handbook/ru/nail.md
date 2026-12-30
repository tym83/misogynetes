# Дело не в гвозде

## Дело не в гвозде

Это дань уважения ролику [*It's Not About the Nail*](https://www.youtube.com/watch?v=-4EDhdAHrOg) Джейсона Хедли (2013). В нём у героини торчит гвоздь во лбу, и она хочет, чтобы её просто выслушали, а герой всё порывается этот гвоздь вытащить. Здесь вместо гвоздя под в состоянии `CrashLoopBackOff`.

```text
$ misogynectl get pods -n shop
NAME     READY   STATUS             RESTARTS      AGE
web-1    0/1     CrashLoopBackOff   6 (40s ago)   9m
I just wanted to share: pod/web-1 in shop, it's CrashLoopBackOff. 🥺
(she just wants to be heard: `misogynectl aga`. Until then she keeps bringing it up, and a fix does not run: exit 75.)

$ misogynectl get ns
…so, about pod/web-1 in shop. 🥺
NAME      STATUS   AGE
default   Active   9d

$ misogynectl top nodes
Are you even listening? pod/web-1 in shop. 😕
...

$ misogynectl delete pod web-1 -n shop
You're not listening to me. I just wanted to share with you. 😢
(nothing ran, exit 75 — `misogynectl aga` to listen, or type it again to insist)

$ misogynectl aga
Thank you. That's all I wanted. 🫶

$ misogynectl get pods -n shop
NAME     READY   STATUS    RESTARTS      AGE
web-1    1/1     Running   6 (25m ago)   40m
Oh, pod/web-1 in shop sorted itself out. Thanks for listening. 🥰
You didn't even try to fix it. That's all I ever wanted. 💕
```

- **Она делится.** Если в выводе ваших команд `get`, `describe`, `logs` или `events` видна неполадка (`CrashLoopBackOff`, `Error`, `OOMKilled`, `ImagePullBackOff`, `NotReady`, перезапуск за последние 5 минут, событие `Warning`, ошибки в журнале), она говорит об этом после вывода kubectl и запоминает объект. Читает она только таблицы и описания, а вывод `-o yaml`, `-o json` и подобный не трогает.
- **Она возвращается к этому снова.** Пока вы не скажете `aga`, каждая ваша команда, о чём бы она ни была, начинается с напоминания о том, что её ещё не выслушали. С каждой командой, которая её игнорирует, она говорит настойчивее: сначала «…so, about pod/web-1», потом «Are you even listening?», потом «Hello??», а дальше «Never mind. It's fine.» вперемежку с упрёками. Само это не проходит, и отпускает её только через сутки.
- **Вы слушаете.** Команда `misogynectl aga` (а также `ага`, `угу`, `uh-huh`, `mhm`, `aha`, `yeah`) не запускает kubectl, а сообщает ей, что вы её услышали, и она успокаивается. После этого можно чинить что угодно. Сколько бы под ни падал по кругу, это одна неполадка: если вы о ней уже выслушали, она не вернётся к этому, пока под не придёт в норму, и только следующая неполадка будет считаться новой.
- **Вы чините.** Пока она не выслушана, любая команда, которая что-то меняет (`delete`, `apply`, `edit`, `patch`, `scale`, `rollout restart`, `set`, `drain`, `cordon`, `label`, `exec` и другие), получает отказ: ничего не запускается, а код завершения равен **75**. Чтобы настоять, повторите ту же команду в течение 2 минут. Она выполнится, вернёт код завершения самого kubectl, а вы услышите: «Fine. Everything's fine. Do what you want.» С этого момента, кроме напоминаний, вы будете получать на каждую команду сухой ответ, пока не скажете `misogynectl aga`. Если вы удалили тот объект, о котором она говорила, или kubectl позже сообщает, что его нет, она перестаёт его упоминать, но сухие ответы остаются до `aga`. Что удалено, она узнаёт из вывода kubectl, поэтому учитывается и удаление по селектору `-l` или по файлу `-f`, а вместе с удалёнными Deployment, ReplicaSet, StatefulSet, DaemonSet, Job или CronJob из её памяти уходят и созданные ими поды (кроме случая `--cascade=orphan`). Под, который заменён при обновлении, она забывает, как только его нет в полном списке подов неймспейса.
- **Всё проходит само.** Когда при следующем чтении объект оказывается исправен, она сообщает об этом и благодарит, что вы её выслушали, а если вы больше ничего и не делали, говорит ещё кое-что приятное. Под считается исправным, если он работает, готов и последний раз перезапускался больше 5 минут назад: при падениях по кругу под ненадолго выглядит готовым после каждого перезапуска, а kubelet выжидает между перезапусками до 5 минут. Если вы её так и не выслушали, она скажет «sorted itself out. Not that you'd notice.» и будет ждать, пока вы не наберёте `aga`.

Она читает вывод тех команд, которые набрали вы, и до вашего терминала он доходит без изменений. Но ждать, пока вы сами посмотрите, она не станет.
