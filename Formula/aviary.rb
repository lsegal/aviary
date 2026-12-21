# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.260'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.260/aviary_v1.0.260_darwin_arm64.tar.gz'
      sha256 'ec16cc16e08ff4688cb0e4773c4a44cb5b43001a5c71236bafcb8584a5b04596'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.260/aviary_v1.0.260_darwin_amd64.tar.gz'
      sha256 'ba37c477cc0610a5e6207ffc8dc9cef1c9c8ce91cbe442eaa352683045e59533'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.260/aviary_v1.0.260_linux_arm64.tar.gz'
      sha256 'f1e6b392ed820497555a42747b0431d1901ab233a1f1125f82cd018ae0a95bfa'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.260/aviary_v1.0.260_linux_amd64.tar.gz'
      sha256 '39e419c8dcd07a3a01f006039921374296b1b9c0672457048dbd9127003217f3'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
