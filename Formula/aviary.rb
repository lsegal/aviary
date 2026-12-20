# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.242'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.242/aviary_v1.0.242_darwin_arm64.tar.gz'
      sha256 'cdbb148818c2ce05a30332f8011cb19fb2621f0ca7b1ecbfa8dfd1393599561a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.242/aviary_v1.0.242_darwin_amd64.tar.gz'
      sha256 '771243cdab071cd74e35b3a0a0c6036f673fa99de2de5bf329504887b192f32c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.242/aviary_v1.0.242_linux_arm64.tar.gz'
      sha256 'a4d85d47e548ba270c3fe4209e8029c578d57e609b8bded3076c72381a583f14'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.242/aviary_v1.0.242_linux_amd64.tar.gz'
      sha256 'a3050651c60589c7d928ffae51b508849dcdc9734c105f86b021ba0abd9ad110'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
