# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.234'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.234/aviary_v1.0.234_darwin_arm64.tar.gz'
      sha256 '6d42f718462063bb8754c3b21331a6408f95e1a7e6b3fa4b4aa36daa1cc04501'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.234/aviary_v1.0.234_darwin_amd64.tar.gz'
      sha256 '6a02d496b237ae489832e84b6dbf4f3d53921ec35a425ffc6748a29a7a4b9c2f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.234/aviary_v1.0.234_linux_arm64.tar.gz'
      sha256 '9ce90cf3bdc895b8a7e1af6860c5e01d85c8a87e0de0486fb1bf1742639f30d4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.234/aviary_v1.0.234_linux_amd64.tar.gz'
      sha256 '6ac4bcbd2c6d0439c3c0d1f2fcf235e5b5b02491068053104ace5cdd6e65958e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
