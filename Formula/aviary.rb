# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.193'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.193/aviary_v1.0.193_darwin_arm64.tar.gz'
      sha256 '5b00ebf518cd4204119278168ce621f71a51078580ea66ca7119e74cb499cf5a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.193/aviary_v1.0.193_darwin_amd64.tar.gz'
      sha256 'e10146f1b09705c875257952a784ebd84befb8d7d9fe4bef07ed69ba108bd999'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.193/aviary_v1.0.193_linux_arm64.tar.gz'
      sha256 '6ee727095f78c98084a990dc781604e9484c7c4a1335ca3e492aee0e7424199c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.193/aviary_v1.0.193_linux_amd64.tar.gz'
      sha256 '6bf5e5978c326555ee26706cd45e2ca476627c4ee6f232bb50f3d4b6a585f851'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
