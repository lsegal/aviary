# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.175'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.175/aviary_v1.0.175_darwin_arm64.tar.gz'
      sha256 '60220a0be5d4aa24686ecd3a48f2c1c8f3ba07176f9483310d693146ae8d6470'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.175/aviary_v1.0.175_darwin_amd64.tar.gz'
      sha256 'a613b8cb8a322e216e6d4540edb1838a854d2c0597c84ee668290aa16be3f26d'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.175/aviary_v1.0.175_linux_arm64.tar.gz'
      sha256 'ca9d80f373fe830c56b40432d755fe8b7d37e170d33a62a22dd753ffd8929219'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.175/aviary_v1.0.175_linux_amd64.tar.gz'
      sha256 '8b24f08c4ecfd638bc9dd173bc0a8ee505c4b0219f3ee43b021aaedee23d5c28'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
