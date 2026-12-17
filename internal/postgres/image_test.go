package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAddImageToProduct(t *testing.T) {
	ctx := context.Background()
	s := &Shop{pg: MustPgPool()}

	if s.pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer s.pg.Close()

	sh := createTestShipment(t, ctx, s, "550e8400-e29b-41d4-a716-446655440201")
	pp := createTestProduct(t, ctx, s, "550e8400-e29b-41d4-a716-446655440202", sh.ID())

	defer func() {
		_, _ = s.pg.Exec(ctx, `DELETE FROM products WHERE id = $1`, pp.ID())
		_, _ = s.pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, sh.ID())
	}()

	require.NoError(t, s.AddImageToProduct(ctx, pp.ID(), "first.jpg"))
	// Повторное добавление того же ключа не должно дублировать запись.
	require.NoError(t, s.AddImageToProduct(ctx, pp.ID(), "first.jpg"))
	require.NoError(t, s.AddImageToProduct(ctx, pp.ID(), "second.png"))

	got, err := s.GetProduct(ctx, pp.ID(), time.Now())
	require.NoError(t, err)
	require.Equal(t, []string{"first.jpg", "second.png"}, got.Product.Photos())
}
