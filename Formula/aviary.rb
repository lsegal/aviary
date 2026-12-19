# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.231'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.231/aviary_v1.0.231_darwin_arm64.tar.gz'
      sha256 '92d2253595c5277bc76451f52ab989b3fe0e26cf183aa80268017f795c2e413d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.231/aviary_v1.0.231_darwin_amd64.tar.gz'
      sha256 '46d610b4c36188beac316bfc90d71feda9713acfbb96d5dcd49f9d35448df7cb'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.231/aviary_v1.0.231_linux_arm64.tar.gz'
      sha256 '9e2db8c6c7350d4071b0b4dfc8ba83e3c2c8a0d03eed9a155be7a3f61abeb73a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.231/aviary_v1.0.231_linux_amd64.tar.gz'
      sha256 '145dec97c4a4e05722ad7d684f4e4edff3b8215ba363daff03e419fa9a409818'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
