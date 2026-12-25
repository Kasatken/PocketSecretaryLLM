import 'package:flutter_test/flutter_test.dart';
import 'package:pocketsecret/core/dates.dart';

void main() {
  final friday = DateTime(2026, 12, 25, 14, 30);

  test('ключ дня совпадает с форматом сервера в обе стороны', () {
    expect(dayKey(DateTime(2026, 3, 7)), '2026-03-07');
    expect(dayFromKey('2026-03-07'), DateTime(2026, 3, 7));
  });

  test('неделя начинается с понедельника, даже если сегодня воскресенье', () {
    expect(startOfWeek(DateTime(2026, 12, 27, 23)), DateTime(2026, 12, 21));
    expect(startOfWeek(DateTime(2026, 12, 21)), DateTime(2026, 12, 21));
  });

  test('день прибавляется и через границу года', () {
    expect(addDays(DateTime(2026, 12, 31, 9, 15), 1), DateTime(2027, 1, 1, 9, 15));
  });

  test('день называется так, как его назвал бы человек', () {
    String name(int days) => relativeDay(addDays(friday, days), friday);
    expect([name(-1), name(0), name(1), name(2)], ['вчера', 'сегодня', 'завтра', 'послезавтра']);
    expect(name(5), 'ср, 30 декабря');
    expect(name(9), '3 января');
    expect(untilDay(addDays(friday, 5), friday), 'среды, 30 декабря');
  });

  test('длительность и часы', () {
    expect([durationText(45), durationText(60), durationText(90)], ['45 мин', '1 ч', '1 ч 30 мин']);
    expect(clockOfMinutes(24 * 60 + 5), '00:05');
    expect(minutesFromClock('15:30'), 930);
  });

  test('слова согласуются с числом', () {
    String tasks(int n) => plural(n, 'дело', 'дела', 'дел');
    expect(
      [tasks(1), tasks(3), tasks(5), tasks(11), tasks(21), tasks(112)],
      ['1 дело', '3 дела', '5 дел', '11 дел', '21 дело', '112 дел'],
    );
  });
}
