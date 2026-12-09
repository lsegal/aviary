# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.137'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.137/aviary_v1.0.137_darwin_arm64.tar.gz'
      sha256 '53737daa6a4166b569607833a2c7e08cd2e705f8b36084f87c95d735e36603f0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.137/aviary_v1.0.137_darwin_amd64.tar.gz'
      sha256 'fb042f19c8b17d9e629e110923d5b2ff9aada2dfd023000ed4eea0d754a3acf8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.137/aviary_v1.0.137_linux_arm64.tar.gz'
      sha256 'e0411b6633d22356015479d7cecf94d4da0a5436ac344120fba34b92d13f657c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.137/aviary_v1.0.137_linux_amd64.tar.gz'
      sha256 'e4ab94203df5ea1dc31482e43904983ae72c133ff285652e687b3396dc0729e7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
