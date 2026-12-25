# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.295'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.295/aviary_v1.0.295_darwin_arm64.tar.gz'
      sha256 '864d6e29a218fe08d6fe32738c3eb49e546d199f1261f24d069cad0714640293'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.295/aviary_v1.0.295_darwin_amd64.tar.gz'
      sha256 'dc0ab7323f846251ecc7619140a501b3ecf945989a78e5927c574daf00bf4d0b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.295/aviary_v1.0.295_linux_arm64.tar.gz'
      sha256 'a97606982872d44345066cf054a6fffea9c3443f28401d6e001264f74e6e9a0f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.295/aviary_v1.0.295_linux_amd64.tar.gz'
      sha256 'eb9fa76023cd7c6eccc48975cc90d34df3e07709b1957173e26702a1b803ee1e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
