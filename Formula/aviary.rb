# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.296'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.296/aviary_v1.0.296_darwin_arm64.tar.gz'
      sha256 'bd229aab9a6fb0e6586184e1374ad6a5f8a2b5888f3cbc8f9db9e87d0b754b34'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.296/aviary_v1.0.296_darwin_amd64.tar.gz'
      sha256 'ea44cf9a9726672dcb5f60350c88ffb9645103401ff86ba902603451519fc5b4'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.296/aviary_v1.0.296_linux_arm64.tar.gz'
      sha256 'ca6999878df2d1c66a87bed8c7cba8d944156dd2e404100f1dc3a701cfbb7ee5'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.296/aviary_v1.0.296_linux_amd64.tar.gz'
      sha256 'adef8d2e2abd4ec4984a692313f47ef4d6c5d24aa5d3eeed70ed91523cb2d0ed'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
