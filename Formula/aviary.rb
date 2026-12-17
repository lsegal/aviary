# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.198'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.198/aviary_v1.0.198_darwin_arm64.tar.gz'
      sha256 'ccb9f4b5481a5a1d90ce59fb11e3dd7cfad47fd446185f1c7354c89f68e63d84'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.198/aviary_v1.0.198_darwin_amd64.tar.gz'
      sha256 'df8bf86727a8ade5dac80a49e341f4259ac16f922dad7f3487d44a3e21364b6e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.198/aviary_v1.0.198_linux_arm64.tar.gz'
      sha256 '002f7ce9688dd17a30e0d32577d2fafaacc791241fc64c74ec67e0e7a27acc2e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.198/aviary_v1.0.198_linux_amd64.tar.gz'
      sha256 'b16f41d74220c642c85f477457df80decf2847d211031c2990ad39b363a43456'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
