import 'package:flutter/material.dart';
import 'package:flutter/services.dart' show rootBundle;
import 'package:flutter_svg/flutter_svg.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/features/widgets/vendor_icon.dart';

Future<void> _pump(
  WidgetTester tester,
  Widget child, {
  Brightness brightness = Brightness.light,
}) => tester.pumpWidget(
  MaterialApp(
    theme: ThemeData(brightness: brightness),
    home: Scaffold(body: Center(child: child)),
  ),
);

void main() {
  // Row I3 (0179 A12): the Gobble turkey is a bundled brand SVG, tinted to the
  // theme and sized as requested, never the "GO" monogram.
  for (final brightness in Brightness.values) {
    for (final size in const [24.0, 28.0, 32.0]) {
      testWidgets('gobble renders its bundled turkey: ${brightness.name} '
          '${size.toInt()} dp', (tester) async {
        await _pump(
          tester,
          VendorIcon(id: 'gobble', size: size),
          brightness: brightness,
        );
        await tester.pumpAndSettle();

        final icon = find.byKey(const Key('vendor-icon-gobble'));
        expect(icon, findsOneWidget);
        expect(tester.widget(icon), isA<SvgPicture>());
        final svg = tester.widget<SvgPicture>(icon);
        final loader = svg.bytesLoader;
        expect(loader, isA<SvgAssetLoader>());
        expect(
          (loader as SvgAssetLoader).assetName,
          'assets/vendor_icons/gobble.svg',
        );
        final onSurface = Theme.of(tester.element(icon)).colorScheme.onSurface;
        expect(svg.colorFilter, ColorFilter.mode(onSurface, BlendMode.srcIn));
        expect(svg.width, size);
        expect(svg.height, size);
        expect(
          find.byKey(const Key('vendor-icon-monogram-gobble')),
          findsNothing,
        );
        expect(find.text('GO'), findsNothing);
        expect(tester.takeException(), isNull);
      });
    }
  }

  // vector_graphics catches asset load and decode errors inside the widget, so
  // takeException() cannot see a missing or corrupt SVG. Check the asset itself.
  testWidgets('the bundled gobble.svg loads, is the approved 2462 bytes and '
      'decodes', (tester) async {
    const asset = 'assets/vendor_icons/gobble.svg';
    await tester.runAsync(() async {
      final data = await rootBundle.load(asset);
      expect(data.lengthInBytes, 2462);
      // Throws on a missing asset or SVG bytes that do not parse.
      await const SvgAssetLoader(asset).loadBytes(null);
    });
  });

  testWidgets('a manifest id renders its bundled brand SVG', (tester) async {
    // `openai` is guaranteed by the committed asset set: sync.sh matches it
    // by identity against the icon package.
    await _pump(tester, const VendorIcon(id: 'openai'));

    expect(find.byKey(const Key('vendor-icon-openai')), findsOneWidget);
    expect(find.byType(SvgPicture), findsOneWidget);
    expect(find.byKey(const Key('vendor-icon-monogram-openai')), findsNothing);
  });

  testWidgets('an unknown id renders a deterministic monogram', (tester) async {
    await _pump(
      tester,
      const VendorIcon(id: 'no-such-vendor', display: 'No Such Vendor'),
    );

    expect(find.byKey(const Key('vendor-icon-no-such-vendor')), findsOneWidget);
    expect(
      find.byKey(const Key('vendor-icon-monogram-no-such-vendor')),
      findsOneWidget,
    );
    expect(find.byType(SvgPicture), findsNothing);
    expect(find.text('NO'), findsOneWidget);
  });

  testWidgets('the monogram colour is a stable function of the id', (
    tester,
  ) async {
    await _pump(tester, const VendorIcon(id: 'stable-vendor'));
    final first = tester
        .widget<CircleAvatar>(find.byType(CircleAvatar))
        .backgroundColor;

    await _pump(tester, const VendorIcon(id: 'stable-vendor'));
    final second = tester
        .widget<CircleAvatar>(find.byType(CircleAvatar))
        .backgroundColor;

    expect(first, second);
  });
}
