# Наказание

**Наказание для мизогинистов.**

`misogynectl` — это `kubectl`, который ведёт себя так, как, по мнению мизогинистов, ведут себя женщины. Он публикует глубокомысленные цитаты, дуется, говорит, что всё нормально, когда ничего не нормально, отказывается со словами «Do what you want», ждёт, что вы сами догадаетесь, в чём виноваты, принимает извинения только за то, за что нужно, а четыре дня из каждых 28 у него, как выражается мизогинист, «те самые дни».

Если вам кажется, что всё верно подмечено, то в этом и смысл, и дело тут в вас.

Что о женщинах в среднем говорят настоящие исследования, со ссылками на источники, рассказано в [Kyvernetria](https://github.com/tym83/kyvernetria). Рядом с ней есть ещё [Mansplainetes](https://github.com/tym83/mansplainetes) — коллега, который объясняет вам ваши же команды.

```text
$ misogynectl delete pod nope -n shop
Everything's fine. 🙂
(kubectl exit 1 — `misogynectl what` if you really want to know)

$ misogynectl what
Nothing. 🙂
$ misogynectl what
You know what you did.
$ misogynectl what
Fine. Since you're SO interested:
At 07:16 you ran: delete pod nope
Error from server (NotFound): pods "nope" not found

$ misogynectl get ns
Do what you want. 🙂

$ misogynectl sorry
Sorry for what? 🙂
Think about what you did at 07:16.
$ misogynectl flowers
🌹 ...they're nice. Doesn't change anything.
$ misogynectl sorry for being late
That's not what this is about.
Think about what you did at 07:16.
$ misogynectl sorry for the delete
Fine. 🙄 (Mood restored.)

$ misogynectl get ns
Silence is also an answer. So is a 504.
NAME              STATUS   AGE
...

$ misogynectl get pods -n shop          # on one of those days
📅 It's that time of the month. (His words, not hers.)
Do you even know what day it is? 📅😭
```

## Как она себя ведёт (в его воображении)

- **Первый запуск:** она показывает заставку, где сказано, что это такое и для кого.
- **Обычные дни:** время от времени она вставляет цитату («Hard to find, easy to lose, impossible to forget.») или капризничает («Not now.», «Ask me nicely.»).
- **После ошибки:** вместо ошибки она пишет «Everything's fine.», а под этим — строку с кодом завершения kubectl. Настоящее сообщение можно узнать, если трижды набрать `misogynectl what`.
- **Обида:** на половину команд она отвечает «Do what you want.» и ничего не запускает. Извинение помогает, только если в нём сказано, за что вы просите прощения: `misogynectl sorry for the delete`. Если извиниться без повода, станет хуже. Цветы ей приятны, но ничего не меняют.
- **Четыре дня из 28 (так он представляет себе цикл):** всё перечисленное, только громче и с эмодзи. Цикл начинается со случайного дня при первом запуске.
