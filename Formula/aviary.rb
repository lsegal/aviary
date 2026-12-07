# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.111'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.111/aviary_v1.0.111_darwin_arm64.tar.gz'
      sha256 '5a43a0b7e8392fcbcacd85b8dac094f873de34d815704821e0b0bec979980b4c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.111/aviary_v1.0.111_darwin_amd64.tar.gz'
      sha256 '674d5859138a1362aaccf5138ddee008b5ba0f3cf5b700ea0b5d62ca481191f2'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.111/aviary_v1.0.111_linux_arm64.tar.gz'
      sha256 '0c3e55276721ee8170d32c5fad696d790ba601e8b834a948de4808a3126f2c5f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.111/aviary_v1.0.111_linux_amd64.tar.gz'
      sha256 'fcde6767d62ba88d3830cea56da8bce575c1919c7a3b6631421415dd8172912b'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
