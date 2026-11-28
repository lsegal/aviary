# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.20'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.20/aviary_v1.0.20_darwin_arm64.tar.gz'
      sha256 '2966d9b92d8022b2e36dbb366e93016f3195d696602bbe0cf53cdfae0f7da2c9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.20/aviary_v1.0.20_darwin_amd64.tar.gz'
      sha256 '2d3f1c772e5bb9fc9c400d539d434940fcf0b4080e25350b44f586d63e72759a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.20/aviary_v1.0.20_linux_arm64.tar.gz'
      sha256 '581079ce52e4942612ffe2268f64db5ea7b097870dbe45b09f99aa818573c115'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.20/aviary_v1.0.20_linux_amd64.tar.gz'
      sha256 '278f28e1cd702710a6c5271128709c6b0fe4241090d4b89368458c2b71d29d53'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
